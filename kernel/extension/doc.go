// Package extension defines typed extension points using only the standard
// library. A point contains a definition and delegates registration and reads to
// the application's registry through Registrar and Source; it owns no storage.
//
// Layer: L0.
//
// Definitions are safe to create in package variables. Invalid names or options
// become Descriptor.Err values for the registry to report at boot. The registry
// also enforces owner prefixes, unique keys, validation, duplicate definitions,
// and its registration lifecycle. Descriptor.SameDefinition distinguishes two
// independent Define calls from repeated use of one point without global state.
//
// Reads fail closed for invalid definitions, nil sources, and contributions that
// are nil or have the wrong type. Key and validation adapters shield callback
// panics. Registrar and Source implementations remain responsible for their own
// error handling, storage isolation, ordering, and concurrency.
package extension
