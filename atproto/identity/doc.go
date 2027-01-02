/*
Package identity provides types and routines for resolving handles and DIDs from the network.

Most software should use the [NewDirectory] constructor to initialize a directory with reasonable safe defaults, and should use the "lookup" methods (LookupDID and LookupHandle) to resolve [Identity] information.

The [Directory] interface abstracts away the specific implementation and makes it possible to layer on caching, persistence, observability, and more.

[BaseDirectory] implements direct identifier resolution from the network. The "resolve" methods (ResolveDID and ResolveHandle) return direct resolution results. The "lookup" methods ensure that bi-directional handle verification always happens, which is what most applications need. It is possible to disable handle verification for efficiency, but this should only be done in special situations.

[CacheDirectory] provides in-process caching, as well as concurrent request coalescing.
*/
package identity
