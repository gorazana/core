// Package phone represents one separately packaged, kit-owned option contract.
// This experiment does not add a renderer or a production registration API.
package phone

import "fmt"

const TypeID = "kit.regional.phone"
const TypeVersion uint16 = 1

type PhoneOptions struct {
	DefaultRegion string `json:"defaultRegion"`
}

// Validate is deliberately narrow: it proves typed option validation, not the
// complete region/telephone semantics of a production phone field.
func Validate(options PhoneOptions) error {
	if len(options.DefaultRegion) != 2 || options.DefaultRegion[0] < 'A' || options.DefaultRegion[0] > 'Z' || options.DefaultRegion[1] < 'A' || options.DefaultRegion[1] > 'Z' {
		return fmt.Errorf("defaultRegion must be two uppercase ASCII letters")
	}
	return nil
}
