# Code Review

## Architecture Violations

### Issue 1: Domain Method Depends on `*sql.DB` and `context.Context`
- **File:** `domain/order.go`, method `Complete`
- **Line:** 21
- **Severity:** CRITICAL
- **Problem:** The `Complete` method accepts `context.Context` and `*sql.DB`, then runs a raw SQL query directly inside the domain layer. Domain entities should only contain business rules and state transitions — they must have zero knowledge of databases, SQL, or any infrastructure.
- **Impact:** The domain is tightly coupled to a specific database. You can't unit-test the simple business rule ("only CONFIRMED orders can be completed") without spinning up a real database. If you ever switch from MySQL to PostgreSQL or a NoSQL store, you'd have to rewrite domain code.
- **Fix:** Remove both parameters. The method should only validate the rule and update in-memory state. New signature: `func (o *Order) Complete() error`. Persistence is handled by the repository, called from the use case layer.

### Issue 2: Logging Inside the Domain Layer
- **File:** `domain/order.go` — `log.Printf("Order %s completed", o.ID)`
- **Line:** 26
- **Severity:** WARNING
- **Problem:** The domain layer directly imports and calls the `log` package. Logging is an infrastructure/side-effect concern and doesn't belong in domain logic. Domain methods should be pure — given the same input, they produce the same result with no side effects beyond state mutation.
- **Impact:** Hidden side effects make domain logic harder to reason about and test. The domain is coupled to Go's standard logger — if you want structured logging or a different backend, you'd need to change domain code.
- **Fix:** Remove the log call from the domain. Log at the use case or handler level instead, where infrastructure concerns are expected.

### Issue 3: Raw SQL Execution Inside Domain Entity
- **File:** `domain/order.go` — `db.ExecContext(ctx, "UPDATE orders SET status = ? WHERE id = ?", ...)`
- **Line:** 28
- **Severity:** CRITICAL
- **Problem:** The domain entity contains a raw SQL `UPDATE` statement. This is a fundamental architecture violation — the domain layer must never know about tables, columns, or query syntax. The domain defines *what* happens (status changes to COMPLETED); the repository defines *how* it's persisted.
- **Impact:** Business logic and persistence are tangled together. Changing the DB schema (e.g., renaming the `status` column) requires editing domain code. The entity is impossible to reuse in a different storage context.
- **Fix:** Move all SQL to the repository layer. The use case calls `order.Complete()` for the business rule, then `repo.Update(ctx, order)` for persistence.

### Issue 4: Use Cases Depend on Concrete Repository Type
- **File:** `usecases/complete_order/interactor.go`, `usecases/bulk_complete/interactor.go`, `usecases/transfer_order/interactor.go`
- **Line:** struct definitions in all three files
- **Severity:** CRITICAL
- **Problem:** All interactors hold `*repo.OrderRepo` — a concrete struct from the infrastructure layer. Use cases should depend on an interface (contract), not a concrete implementation. This violates the Dependency Inversion Principle.
- **Impact:** Can't swap the repository for testing (mocks/fakes) or switch to a different storage backend without modifying use case code. The use case layer is coupled to a specific infrastructure implementation.
- **Fix:** Define an `OrderRepository` interface in `contracts/` and make interactors depend on it.

### Issue 5: Missing `errors` Import
- **File:** `domain/order.go`
- **Line:** 22 (`errors.New(...)`)
- **Severity:** WARNING
- **Problem:** The code calls `errors.New("cannot complete")` but the `errors` package is not listed in the imports. This means the code doesn't compile at all.
- **Impact:** Build failure — the project won't even run.
- **Fix:** Add `"errors"` to the import block.

---

## Concurrency Bugs

### Issue 6: Data Race on `lastErr` in `bulk_complete`
- **File:** `usecases/bulk_complete/interactor.go`
- **Line:** 17 (declaration), 25 and 30 (writes)
- **Severity:** CRITICAL
- **Problem:** Multiple goroutines write to the shared `lastErr` variable without any synchronization (no mutex, no channel). In Go, `error` is an interface — internally stored as two words (type pointer + data pointer). When multiple goroutines write simultaneously, the Go memory model provides no atomicity guarantee for multi-word values. The main goroutine reading `lastErr` after `wg.Wait()` can see a **torn value** — the type pointer from one goroutine's error combined with the data pointer from another. This creates a corrupt interface.
- **Impact:**
  - Calling `.Error()` on a corrupt interface can **panic** (nil dereference or segfault).
  - **Lost errors**: only the last write survives. If 99/100 orders fail but the last goroutine succeeds and writes `nil`, the caller thinks everything is fine.
  - The bug is **non-deterministic** — it depends on goroutine scheduling, nearly impossible to catch without `go test -race`.
- **Fix:** Use `sync.Mutex` protecting an error slice, or use `errgroup.Group` from `golang.org/x/sync/errgroup` which handles synchronization internally.

### Issue 7: Unbounded Goroutine Spawning
- **File:** `usecases/bulk_complete/interactor.go`
- **Line:** 14–31 (the `for` loop)
- **Severity:** WARNING
- **Problem:** A new goroutine is launched for every order ID with no concurrency limit. If `orderIDs` has 10,000 entries, you get 10,000 goroutines all hitting the database at the same time.
- **Impact:** Database connection pool exhaustion, excessive memory usage, possible OOM kill, cascading failures. In production, this can take down not just this service but any downstream dependency.
- **Fix:** Use `errgroup.SetLimit(n)` or a semaphore (buffered channel) to cap the number of concurrent goroutines.

---

## Transaction Integrity Bugs

### Issue 8: Non-Atomic Transfer in `transfer_order`
- **File:** `usecases/transfer_order/interactor.go`
- **Line:** 14–23
- **Severity:** CRITICAL
- **Problem:** `Update` (changing the customer ID) and `CreateAuditLog` (recording the transfer) run as two separate, independent database operations with no transaction. If `Update` succeeds but `CreateAuditLog` fails (network error, constraint violation, context timeout), the database is left in an **inconsistent state**: the order belongs to the new customer, but there's no audit record that the transfer happened.
- **Impact:**
  - **Audit/compliance failure** — a transfer happened with no trail. No way to know who the previous customer was.
  - The function returns an error, so the caller might **retry** — potentially causing a redundant `Update` or other side effects.
  - In regulated environments, this is a data integrity violation that could have legal consequences.
- **Fix:** Wrap both operations in a single database transaction using the Unit of Work / Plan pattern. If either step fails, the entire transaction rolls back — either both succeed or neither does.

---

## Other Issues

### Issue 9: `float64` for Money
- **File:** `domain/order.go` — `Total float64`
- **Line:** 13
- **Severity:** CRITICAL
- **Problem:** `float64` suffers from floating-point rounding errors. Classic example: `0.1 + 0.2 = 0.30000000000000004`. For financial calculations, this leads to off-by-one-cent bugs.
- **Impact:** Incorrect totals in invoices, failed reconciliations, potential financial losses at scale. These bugs are subtle and accumulate over time.
- **Fix:** Use `int64` in the smallest currency unit (e.g., `TotalCents int64` for cents) or a dedicated decimal library like `shopspring/decimal`.

### Issue 10: Vague Error Messages
- **File:** `domain/order.go` — `errors.New("cannot complete")`
- **Line:** 22
- **Severity:** WARNING
- **Problem:** The error message "cannot complete" provides no context — no order ID, no current status, no explanation of why it failed. There are no typed/sentinel errors, so callers can't programmatically distinguish between failure reasons.
- **Impact:** Hard to debug in production. Logs are unhelpful. You can't write error-handling logic that reacts differently to "wrong status" vs. "order not found."
- **Fix:** Use sentinel errors like `ErrInvalidStatusTransition` and include context: `fmt.Errorf("%w: cannot complete order in status %q", ErrInvalidStatusTransition, o.Status)`.

### Issue 11: No Context Cancellation in `bulk_complete`
- **File:** `usecases/bulk_complete/interactor.go`
- **Line:** 14–31
- **Severity:** WARNING
- **Problem:** If one goroutine fails, the rest keep running. There's no mechanism to cancel remaining work when an error occurs. The parent context is shared but not wrapped in a cancellable context.
- **Impact:** Wasted resources — if the first order out of 1,000 fails and you want fail-fast semantics, the remaining 999 goroutines still execute and hit the database for nothing.
- **Fix:** Use `errgroup.WithContext()` — it creates a derived context that's cancelled on the first error, allowing remaining goroutines to bail out early.

### Issue 12: In-Memory State Mutated Before Persistence Confirms
- **File:** `domain/order.go` — `o.Status = "COMPLETED"` before the SQL query
- **Line:** 24
- **Severity:** WARNING
- **Problem:** The status is changed to `"COMPLETED"` in memory *before* the database `UPDATE` runs. If the SQL call fails, the in-memory object says "COMPLETED" while the database still holds the old status.
- **Impact:** Any code that continues working with this object after a failed persistence will think the order is completed when it's not. This can lead to incorrect downstream decisions (e.g., triggering shipping for an order that wasn't actually completed).
- **Fix:** In the corrected architecture, the domain only mutates in-memory state, and the use case handles persistence separately. If `repo.Update` fails, the caller can discard the mutated object and handle the error appropriately.
