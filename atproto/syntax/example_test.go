package syntax

import (
	"encoding/json"
	"fmt"
)

func ExampleParseDID() {

	// parse untrusted input (eg, from the network)
	untrusted := "did:web:one.example.com"
	did, err := ParseDID(untrusted)
	if err != nil {
		panic(err)
	}

	fmt.Println(did.String())

	// Output: did:web:one.example.com
}

func ExampleParseHandle() {

	type SomeData struct {
		Username Handle `json:"username"`
		Text     string `json:"text"`
	}

	var obj SomeData

	// expect to fail with invalid syntax
	invalidBytes := []byte(`{
		"username": "blah",
		"text": "hello world"
	}`)
	err := json.Unmarshal(invalidBytes, &obj)
	if err == nil {
		panic(err)
	}

	// expect to succeed
	validBytes := []byte(`{
		"username": "user.example.com",
		"text": "hello world"
	}`)
	err = json.Unmarshal(validBytes, &obj)
	if err != nil {
		panic(err)
	}

	fmt.Println(obj.Username)
	// Output: user.example.com
}
