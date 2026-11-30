package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"reflect"

	"example.invalid/gorazana/ui-phase0-codegen/wire"
)

func main() {
	verify := flag.String("verify", "", "strictly decode this JSON and compare it with the Go fixture")
	flag.Parse()
	want, err := wire.Fixture()
	if err != nil {
		fail(err)
	}
	if *verify == "" {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(want); err != nil {
			fail(err)
		}
		return
	}
	file, err := os.Open(*verify)
	if err != nil {
		fail(err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var got wire.Proof
	if err := decoder.Decode(&got); err != nil {
		fail(err)
	}
	var trailing json.RawMessage
	if err := decoder.Decode(&trailing); err != io.EOF {
		fail(fmt.Errorf("trailing JSON"))
	}
	if !reflect.DeepEqual(got, want) {
		fail(fmt.Errorf("Go/TypeScript/Go value mismatch"))
	}
	fmt.Println("Go/TypeScript/Go fixture round trip passed")
}

func fail(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
