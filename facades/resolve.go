package facades

import "fmt"

// Resolve returns a provider-bound contract, checking the container's result type.
func Resolve[T any](key any) (T, error) {
	var zero T
	value, err := App().Make(key)
	if err != nil {
		return zero, err
	}
	result, ok := value.(T)
	if !ok {
		return zero, fmt.Errorf("container binding %v has unexpected type %T", key, value)
	}
	return result, nil
}
