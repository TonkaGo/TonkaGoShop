package shop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/TonkaGo/TonkaGoCore/bundle"
	"github.com/TonkaGo/TonkaGoCore/site"
)

// Store gives the public forms what the page reader cannot: the stored
// state of unpublished objects (orders, customers, redemptions) and a
// lock for steps that must not run twice at once. Nothing read here is
// shown to a visitor.
type Store interface {
	// Object returns one object, published or not (nil when missing).
	Object(ctx context.Context, id int64) (*site.Object, error)
	// Find lists the objects of a class whose field has exactly this
	// value, published or not, oldest first.
	Find(ctx context.Context, classKey, field, value string) ([]site.Object, error)
	// Lock waits until no other request, on any instance, holds name.
	Lock(ctx context.Context, name string) (unlock func(), err error)
}

type storeBox struct{ Store }

var boundStore atomic.Pointer[storeBox]

// BindStore sets the store of the public forms; the bundle does it when
// the host starts. The returned function restores the previous one.
func BindStore(store Store) (restore func()) {
	previous := boundStore.Swap(&storeBox{store})
	return func() { boundStore.Store(previous) }
}

func currentStore() Store {
	if box := boundStore.Load(); box != nil {
		return box.Store
	}
	return nil
}

// storedObject reads an object with the store. Without the bundle only
// published objects are visible.
func storedObject(ctx context.Context, objects site.ObjectReader, id int64) (*site.Object, error) {
	if store := currentStore(); store != nil {
		return store.Object(ctx, id)
	}
	slog.WarnContext(ctx, "shop: the bundle is not registered, unpublished objects are not readable", "object", id)
	return objects.ByID(ctx, id)
}

// storedObjects is storedObject for all objects with one field value.
func storedObjects(ctx context.Context, objects site.ObjectReader, classKey, field, value string) ([]site.Object, error) {
	if store := currentStore(); store != nil {
		return store.Find(ctx, classKey, field, value)
	}
	found := []site.Object{}
	for page := 1; ; page++ {
		paged, err := objects.List(ctx, site.ObjectFilter{
			ClassKey: classKey, Page: page, PerPage: 200,
			Fields: []site.ObjectCondition{{Field: field, Value: value}},
		})
		if err != nil {
			return nil, err
		}
		found = append(found, paged.Items...)
		if len(paged.Items) < 200 {
			return found, nil
		}
	}
}

// newKey is a key for a new object. Its random end keeps two requests at
// the same moment from choosing the same one.
func newKey(name string) string {
	suffix := make([]byte, 6)
	_, _ = rand.Read(suffix) // never fails
	return name + "-" + hex.EncodeToString(suffix)
}

// storeNew creates an object of a visitor.
func storeNew(ctx context.Context, objects site.FormObjects, folderPath, name, classKey string, data map[string]any) (site.CreatedObject, error) {
	folder, err := objects.EnsureFolder(ctx, folderPath)
	if err != nil {
		return site.CreatedObject{}, fmt.Errorf("ensure folder %s: %w", folderPath, err)
	}
	return objects.Create(ctx, site.NewObject{ParentID: &folder, Key: newKey(name), ClassKey: classKey, Data: data})
}

// lockStore runs one request after the other for the same name.
func lockStore(ctx context.Context, name string) (func(), error) {
	if store := currentStore(); store != nil {
		return store.Lock(ctx, name)
	}
	return func() {}, nil
}

// hostStore implements Store on the bundle host.
type hostStore struct {
	host   bundle.Host
	access bundle.Access
	// turn lets one request per instance wait for a database lock, so
	// waiting requests cannot use up the connections the holder needs.
	turn     chan struct{}
	pages    pageCache
	settings settingsCache
}

// BindHost connects the public forms to the host.
func BindHost(host bundle.Host) {
	store := &hostStore{host: host, access: host.SystemAccess("shop forms"), turn: make(chan struct{}, 1)}
	BindStore(store)
	store.upgradeSchema()
}

// query visits the matching objects of one class in the order of their id.
func (s *hostStore) query(ctx context.Context, classKey string, query bundle.ObjectQuery, visit func(site.Object)) error {
	queries, ok := s.host.(bundle.ObjectQueryHost)
	if !ok {
		return errors.New("shop: the TonkaGo host is too old for this bundle")
	}
	classes, err := s.host.Classes(ctx)
	if err != nil {
		return err
	}
	index := slices.IndexFunc(classes, func(class bundle.ClassInfo) bool { return class.Key == classKey })
	if index < 0 {
		return nil // the class is not installed, so it has no objects
	}
	query.ClassID = classes[index].ID
	return queries.EachObject(ctx, s.access, query, func(object bundle.Object) bool {
		visit(site.Object{ID: object.ID, Key: object.Key, Path: object.Path, ClassKey: object.ClassKey, Data: object.Data})
		return true
	})
}

// eachObject visits the objects of a class. Published variants come with
// the values of their product.
func (s *hostStore) eachObject(ctx context.Context, classKey string, published bool, visit func(site.Object)) error {
	query := bundle.ObjectQuery{}
	if published {
		query.Published, query.Inherited = &published, true
	}
	return s.query(ctx, classKey, query, visit)
}

func (s *hostStore) productBySlug(ctx context.Context, slug string) (found *site.Object, err error) {
	published, id := true, int64(0)
	err = s.query(ctx, classProduct, bundle.ObjectQuery{Published: &published, WithoutData: true}, func(object site.Object) {
		if object.Path == productsFolder+"/"+slug {
			id = object.ID
		}
	})
	if err != nil || id == 0 {
		return nil, err
	}
	err = s.query(ctx, classProduct, bundle.ObjectQuery{IDs: []int64{id}, Published: &published, Inherited: true}, func(object site.Object) { found = &object })
	return found, err
}

func (s *hostStore) Object(ctx context.Context, id int64) (*site.Object, error) {
	object, err := s.host.GetObject(ctx, s.access, id)
	if errors.Is(err, bundle.ErrNotFound) {
		return nil, nil
	}
	if err != nil || object == nil {
		return nil, err
	}
	return &site.Object{ID: object.ID, Key: object.Key, Path: object.Path, ClassKey: object.ClassKey, Data: object.Data}, nil
}

func (s *hostStore) Find(ctx context.Context, classKey, field, value string) ([]site.Object, error) {
	data, err := json.Marshal(map[string]string{field: value})
	if err != nil {
		return nil, err
	}
	found := []site.Object{}
	if err := s.query(ctx, classKey, bundle.ObjectQuery{Data: data}, func(object site.Object) { found = append(found, object) }); err != nil {
		return nil, fmt.Errorf("find %s: %w", classKey, err)
	}
	return found, nil
}

func (s *hostStore) Lock(ctx context.Context, name string) (func(), error) {
	select {
	case s.turn <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	release := func() { <-s.turn }
	tx, err := s.host.DB().Begin(ctx)
	if err != nil {
		release()
		return nil, fmt.Errorf("shop lock: %w", err)
	}
	unlock := func() {
		_ = tx.Rollback(context.WithoutCancel(ctx))
		release()
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "shop:"+strings.ToLower(name)); err != nil {
		unlock()
		return nil, fmt.Errorf("shop lock: %w", err)
	}
	return unlock, nil
}
