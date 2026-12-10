package dsess_test

import (
	"encoding/json"
	"fmt"

	"github.com/bluespada/dsess"
)

func ExampleDB_Set() {
	db, err := dsess.OpenMemory(nil)
	if err != nil {
		fmt.Println("open failed")
		return
	}
	defer db.Close()
	if _, err := db.Set("todo:1", json.RawMessage(`{"title":"ship dsess","done":false}`)); err != nil {
		fmt.Println("set failed")
		return
	}
	value, ok, err := db.Get("todo:1", dsess.GetOptions{})
	if err != nil || !ok {
		fmt.Println("get failed")
		return
	}
	fmt.Println(string(value))
	hits, err := db.Find(dsess.FindQuery{Text: "ship"})
	if err != nil {
		fmt.Println("find failed")
		return
	}
	fmt.Printf("hits=%d\n", len(hits))
	// Output:
	// {"title":"ship dsess","done":false}
	// hits=1
}
