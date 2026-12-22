package shop

import (
	"testing"

	"github.com/TonkaGo/TonkaGoCore/bundle/bundletest"
)

func TestSchemaFollowsTheRulesOfTheCMS(t *testing.T) {
	schema, err := Schema()
	if err != nil {
		t.Fatal(err)
	}
	if err := bundletest.CheckSchema(schema); err != nil {
		t.Fatal(err)
	}
}
