# mini_DB

mini_DB is a small B-Tree database engine written in Go. It implements fixed-
size page storage, leaf/internal node layouts, cursor-based scans, node split
logic, and persistence to disk through a minimal SQL-like interface (`INSERT`
and `SELECT`).

The project is intentionally limited in scope so the storage-engine mechanics
stay visible. It is not a production database, but it is a complete technical
exercise in how data moves from parsed input to durable on-disk pages.

## Architecture

The implementation is split into a small set of layers that map directly to the
core database responsibilities:

```mermaid
flowchart TD
    A[Statement parser] --> B[Table operations]
    B --> C[Cursor / search]
    B --> D[B-Tree insert / split logic]
    D --> E[Node helpers]
    E --> F[Pager]
    F --> G[(Database file)]
```

- `statement.go` parses user input into a `Statement` and validates field
  length and ID constraints.
- `table.go` finds the insertion point, handles root setup, and routes to leaf
  or internal traversal as needed.
- `bTree.go` implements leaf splits, internal splits, key promotion, and root
  replacement.
- `node.go` defines the binary layout for both node types and exposes typed
  accessors over the raw page bytes.
- `pager.go` loads pages from disk on demand, caches them in memory, and
  flushes dirty pages on close.
- `row.go` serializes `Row` values into a fixed binary format and reconstructs
  them when scanning.
- `cursor.go` walks the leaf chain in key order and exposes scan positions.

## Data layout

The storage format is deliberately simple:

- pages are 4096 bytes
- each node begins with a shared header containing node type, root flag, and
  parent pointer
- leaf nodes store a cell count, next-leaf pointer, then sorted key/value cells
- internal nodes store a key count, a right-child pointer, then child/key cells
- each row is serialized into a fixed-width binary blob so values can be copied
  directly into leaf cells

That layout makes offsets predictable and keeps insert/split logic compact, but
it also means the schema is fixed-width and not dynamically extensible.

## Control flow

An insert follows a simple path:

1. Parse the statement into a typed `Statement`.
2. Traverse the tree to find the target leaf.
3. Use a binary search over the leaf or internal node keys to determine the
   correct slot.
4. Insert directly into the leaf when space is available.
5. Split the leaf when it is full, redistribute cells, and update the sibling
   chain.
6. Promote the new separator key into the parent, splitting internal nodes when
   needed.
7. If the root overflows, create a new root and reattach the tree.

That sequence is the core of the project. The code is focused on preserving
sorted order and structural integrity as the tree mutates.

## Design tradeoffs

The implementation favors explicitness over breadth.

- Fixed-size rows make serialization simple and predictable, but they limit
  schema flexibility.
- A single page cache keeps the implementation understandable, but it is not a
  full buffer pool with eviction or replacement policy.
- Flush-on-close persistence keeps the storage layer small, but it does not add
  crash recovery, WAL, or transactional guarantees.
- The code is single-process oriented, which is enough to demonstrate the tree
  mechanics without introducing concurrency control.

Those choices are deliberate. They keep the implementation small enough to read
in one sitting while still exposing the hard parts of storage engines: page
layout, tree mutation, ordered reads, and persistence.

## Testing scope

The test suite focuses on behavior that matters for a storage engine:

- insertion into an empty database
- persistence across reopen/close cycles
- duplicate key handling
- validation of field length constraints
- leaf ordering after out-of-order inserts
- root splits and bulk insert behavior

The tests are intentionally integration-heavy because the important failures are
structural: if a split or pointer update is wrong, scans or persistence break.

## Build and test

Requirements: Go 1.20+.

Run the full test suite:

```bash
go test ./...
```

Run one of the end-to-end tests:

```bash
go test ./db_test -run TestPersistenceAfterBulkInsert -v
```

## Project structure

- `db/` contains the database engine: pager, nodes, B-Tree logic, row
  serialization, cursor traversal, and statement execution.
- `db_test/` contains integration-style tests that exercise persistence,
  ordering, page splits, and edge cases.

## Notes

This project is intentionally focused on storage-engine fundamentals rather than
production features like transactions, concurrency control, query planning, or
crash recovery.
