package manifest

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// APIVersion is a capability interface version. Major identifies compatibility;
// Minor identifies the minimum supported revision. Its JSON form is "major.minor".
// Components are non-negative integers without leading zeroes.
type APIVersion struct {
	Major int
	Minor int
}

// MarshalJSON preserves the manifest's major.minor string representation.
func (v APIVersion) MarshalJSON() ([]byte, error) {
	if err := v.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(strconv.Itoa(v.Major) + "." + strconv.Itoa(v.Minor))
}

// UnmarshalJSON accepts only a major.minor string. Failure leaves v unchanged.
func (v *APIVersion) UnmarshalJSON(raw []byte) error {
	if v == nil {
		return fmt.Errorf("API version receiver is nil")
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return fmt.Errorf("API version must be a major.minor string: %w", err)
	}
	parsed, err := parseAPIVersion(text)
	if err != nil {
		return err
	}
	*v = parsed
	return nil
}

func (v APIVersion) validate() error {
	if v.Major < 0 || v.Minor < 0 {
		return fmt.Errorf("API version components must be non-negative integers")
	}
	return nil
}

func parseAPIVersion(text string) (APIVersion, error) {
	if !interfaceVersionCheck.MatchString(text) {
		return APIVersion{}, fmt.Errorf("invalid major.minor API version")
	}
	major, minor, _ := strings.Cut(text, ".")
	var version APIVersion
	var err error
	version.Major, err = strconv.Atoi(major)
	if err != nil {
		return APIVersion{}, fmt.Errorf("invalid API version major: %w", err)
	}
	version.Minor, err = strconv.Atoi(minor)
	if err != nil {
		return APIVersion{}, fmt.Errorf("invalid API version minor: %w", err)
	}
	return version, nil
}

// Keep the string schema and Go's semantic integer values in agreement, including
// overflow. Shorter decimal spellings and each smaller equal-length prefix are
// valid; only the final alternative equals the largest representable integer.
func integerPattern() string {
	maximum := strconv.Itoa(int(^uint(0) >> 1))
	choices := []string{"0", fmt.Sprintf(`[1-9][0-9]{0,%d}`, len(maximum)-2)}
	for i, digit := range []byte(maximum) {
		first := byte('0')
		if i == 0 {
			first = '1'
		}
		if digit <= first {
			continue
		}
		choice := maximum[:i] + fmt.Sprintf("[%c-%c]", first, digit-1)
		if remaining := len(maximum) - i - 1; remaining > 0 {
			choice += fmt.Sprintf(`[0-9]{%d}`, remaining)
		}
		choices = append(choices, choice)
	}
	return "(" + strings.Join(append(choices, maximum), "|") + ")"
}
