# 0005 — clear-checked discards the cart

## Context

`M2-shopping.md` lists `clear-checked` and a "limpar marcados" action but does not
say whether it deletes the checked items or merely unchecks them. The checked
group already sinks under "no carrinho", so unchecking would duplicate `uncheck`.

## Decision

`POST /shopping-lists/{id}/clear-checked` deletes every item with `checked_at`
set. The list itself stays open and ready to be reused or archived. Deleting a
list that still has items remains a 409; archiving is the way to keep history.

## Consequences

The UI asks for confirmation before discarding. A future inventory milestone can
add a separate "guardar no estoque" action without changing this endpoint.
