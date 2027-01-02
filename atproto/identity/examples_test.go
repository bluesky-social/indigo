package identity

import (
	"context"
	"fmt"

	"github.com/bluesky-social/indigo/atproto/syntax"
)

func ExampleNewDirectory() {
	ctx := context.TODO()
	dir := NewDirectory(
		WithUserAgent("indigo-example/1.0"),
	)

	ident, err := dir.LookupHandle(ctx, syntax.Handle("atbin.dev"))
	if err != nil {
		panic(err)
	}

	fmt.Println(ident.PDSEndpoint())
}
