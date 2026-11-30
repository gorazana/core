package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	uidraft "example.invalid/gorazana/ui-phase0-contract"
)

func main() {
	benchmark := flag.Bool("benchmark", false, "emit only the validated benchmark schema")
	flag.Parse()
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	if *benchmark {
		schema, err := uidraft.BenchmarkSchema()
		if err == nil {
			err = encoder.Encode(schema)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	for _, example := range []func() (uidraft.Resource, uidraft.ValidationContext){uidraft.MembersExample, uidraft.LoginExample} {
		resource, ctx := example()
		if err := uidraft.ValidateDraft(resource, ctx); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	output := struct {
		Schemas []uidraft.PageSchema                           `json:"schemas"`
		Data    uidraft.DataResponse[uidraft.MemberListData]   `json:"dataResponse"`
		Form    uidraft.DataResponse[uidraft.MemberFormData]   `json:"formResponse"`
		Detail  uidraft.DataResponse[uidraft.MemberDetailData] `json:"detailResponse"`
		Login   uidraft.DataResponse[uidraft.LoginData]        `json:"loginResponse"`
	}{Schemas: uidraft.ExampleSchemas(), Data: uidraft.MemberListResponse(), Form: uidraft.MemberFormResponse(), Detail: uidraft.MemberDetailResponse(), Login: uidraft.LoginResponse()}
	if err := encoder.Encode(output); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
