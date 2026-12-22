package shop

import (
	"net/url"
	"os"
	"strings"

	"github.com/TonkaGo/TonkaGoCore/site"
)

// BrickControllers give the shop bricks the addresses of the shop pages in
// the language of the surrounding page.
func BrickControllers() map[string]site.BrickController {
	return map[string]site.BrickController{
		"shop-add-to-cart":  {Submit: addBrickForm},
		"shop-cart":         {Action: brickLinks},
		"shop-product-list": {Action: brickLinks},
	}
}

func brickLinks(c *site.BrickContext) (site.Vars, error) {
	links := linksFor(c, strings.TrimSpace(os.Getenv(SiteKeyEnv)), c.Language)
	// Editors can choose another page of this website, not another website.
	if path := strings.TrimSpace(c.Text("cart_path")); localPath(path) {
		links.Cart = path
	}
	return site.Vars{"Links": links}, nil
}

// localPath accepts only addresses that stay on the website.
func localPath(path string) bool {
	if path == "" || strings.ContainsAny(path, "\\\r\n\t") || strings.HasPrefix(path, "//") {
		return false
	}
	address, err := url.Parse(path)
	return err == nil && address.Scheme == "" && address.Host == "" && address.User == nil
}

// addBrickForm puts the product that the editor chose into the cart.
func addBrickForm(c *site.BrickFormContext) error {
	c.Values.Set("product", c.Setting("product"))
	result, err := localizedForm(addForm)(c, c.DocumentFormRequest)
	if err != nil {
		return err
	}
	for field, message := range result.Errors {
		c.Fail(field, message)
	}
	c.Flash(result.Flash)
	c.RedirectTo(result.Redirect)
	return nil
}
