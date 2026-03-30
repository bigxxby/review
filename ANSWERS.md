# Answers

## Q1: In `bulk_complete`, multiple goroutines write to `lastErr`. What SPECIFIC bug can occur?

The specific bug is a **data race that can cause a runtime panic**, not just lost errors.

In Go, `error` is an interface. Under the hood, an interface value is stored as **two words in memory**: a pointer to the type descriptor and a pointer to the actual data. When multiple goroutines write to `lastErr` at the same time without synchronization, the Go memory model gives you zero guarantees about atomicity for multi-word values.

This means the main goroutine reading `lastErr` after `wg.Wait()` can see a **torn value** — the type pointer from one goroutine's error combined with the data pointer from a completely different goroutine's error. The result is a corrupt interface where the type and data don't match.

What happens in practice:
1. **Panic** — calling `.Error()` on the corrupt interface tries to call a method through the wrong type's vtable, causing a nil pointer dereference or segfault.
2. **Lost errors** — only the last write survives. If 99 out of 100 orders fail, but the 100th goroutine succeeds and writes `nil` last, `lastErr == nil` and the caller thinks everything worked fine.
3. **Non-deterministic** — the bug appears differently on each run depending on goroutine scheduling. Almost impossible to reproduce without `go test -race`.

Fix: use a `sync.Mutex` protecting an error slice, or `errgroup.Group` which handles synchronization internally.

---

## Q2: In `transfer_order`, if `Update` succeeds but `CreateAuditLog` fails

**What is the state of the database?**

The database is **inconsistent**:
- The `orders` table has the order with `customer_id` set to the new customer — the transfer is persisted.
- The `audit_logs` table has **no record** of this transfer.

So the transfer happened silently with no trail. There's no way to know who the previous customer was, when it happened, or that it happened at all. The function returns an error, so the caller might retry — which could cause a redundant `Update` or other unintended side effects.

**How to fix using the Plan pattern:**

The Plan pattern separates "deciding what to do" from "doing it." The use case first gathers data and makes decisions, then executes all mutations atomically within a single database transaction.

```go
func (uc *Interactor) Execute(ctx context.Context, orderID, newCustomerID string) error {
    order, err := uc.repo.Retrieve(ctx, orderID)
    if err != nil {
        return fmt.Errorf("retrieve order: %w", err)
    }

    oldCustomerID := order.CustomerID
    order.CustomerID = newCustomerID

    // Both operations run inside one transaction
    return uc.repo.WithTransaction(ctx, func(tx TxRepo) error {
        if err := tx.Update(ctx, order); err != nil {
            return fmt.Errorf("update order: %w", err)
        }
        if err := tx.CreateAuditLog(ctx, orderID, "TRANSFERRED", oldCustomerID, newCustomerID); err != nil {
            return fmt.Errorf("create audit log: %w", err)
        }
        return nil
    })
}
```

If `CreateAuditLog` fails, the transaction rolls back, and `Update` is reverted too. Either both succeed or neither does.

---

## Q3: The domain method `Complete` accepts `context.Context` and `*sql.DB`. Why is this a violation?

This violates the **Dependency Rule** of Clean Architecture: inner layers (domain) must never depend on outer layers (infrastructure).

`*sql.DB` is a direct dependency on the `database/sql` package — that's infrastructure. The method then executes a raw SQL `UPDATE` query, meaning the domain entity knows about table names, column names, and query syntax. `context.Context` here is used for database query cancellation, which is also an infrastructure concern.

Why this is a problem:
1. **Can't test without a database** — to test a simple rule ("only CONFIRMED orders can complete"), you need a running DB.
2. **Two responsibilities in one method** — business state transition AND persistence. Violates Single Responsibility.
3. **Not portable** — switching from SQL to NoSQL, an API, or event sourcing means rewriting domain code.

**Correct signature:**

```go
func (o *Order) Complete() error {
    if o.Status != StatusConfirmed {
        return ErrInvalidStatusTransition
    }
    o.Status = StatusCompleted
    return nil
}
```

The method validates the business rule and mutates in-memory state. No parameters needed — the entity already has `o.Status`. Persistence happens in the use case: call `order.Complete()`, then `repo.Update(ctx, order)`.

---

## Q4: Besides "source could be nil", what ELSE could `source, _ := uc.repo.Retrieve(...)` hide?

Ignoring the error hides much more than a nil pointer:

1. **Context cancellation / timeout** — the request may have been cancelled (user disconnected, deadline exceeded). The code continues executing operations that the system decided should stop, potentially mutating data that shouldn't be touched.

2. **Database failure** — the DB could be down, connection pool exhausted, or network partitioned. The code proceeds as if everything is fine, working with a zero-value struct (empty strings, zero balance) instead of real data.

3. **Authorization errors** — the repository might check row-level permissions. If a "permission denied" error is ignored, the code operates on data the user shouldn't have access to.

4. **"Not found" vs "error" ambiguity** — without the error, you can't tell if the account doesn't exist (404) or if there was a system failure (500). These need completely different handling.

5. **Silent mutations on phantom data** — if this is a transfer use case, the code might debit a zero-value source account (balance = 0) and credit the destination. This effectively creates money out of nothing — a financial integrity violation that passes all nil checks because the struct exists, it just has garbage data.
