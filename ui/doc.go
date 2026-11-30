// Package ui describes kit-owned interfaces without depending on a renderer,
// transport, database, or application domain. Modules declare resources and
// concrete DTOs; an application selects reviewed kit contracts and compiles an
// immutable registry after its routes and permissions have been registered.
//
// The two wire majors in this package are explicitly prerelease contracts. V1
// has a different envelope from V2 and cannot represent compound accessories,
// drawers, or named workspace actions. Neither denotes a previously released
// production UI protocol.
//
// Compilation validates declarations, not authorization decisions. An outer
// adapter must authorize every schema/data request before conditional caching,
// and execution endpoints must independently enforce current permissions and
// validate input. A browser control never grants authority.
//
// TypeSpec[O] keeps option constructors concrete while TypeDefinition exposes
// immutable metadata to build tools. The application catalogue selects kit and
// plugin types; modules do not extend a runtime union or supply renderer code,
// styles, class names, arbitrary maps, or custom JSON codecs. Field, column,
// and filter types default to scalar cardinality; collection renderers declare
// ManyObjects explicitly.
//
// Declared DTOs use their exact JSON member names. All non-optional members
// must be present on the wire, including false booleans and zero numbers. The
// ui struct tag supports enum, portable full-match pattern, numeric min/max,
// and Unicode-codepoint minlen/maxlen constraints. These constraints are
// available to code generators; a TypeSpec.Validate function is an additional
// server-only check and is never claimed to be translated into JavaScript.
//
// Submitted input DTOs and safe echoed values DTOs are separate declarations.
// Secret fields cannot read values or occur in the echoed DTO. Data snapshots
// retain schemaRef, data, controls, and fieldErrors. The authoritative context
// scope belongs to the transport adapter; generation/request numbers are only
// correlation. Consumers accept an exact current context and replace the
// entire snapshot, treating absent action controls as denied.
package ui
