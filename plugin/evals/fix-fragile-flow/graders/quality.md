---
type: llm
focus: {source: file, path: flows/checkout.yaml}
---
PASS only if the rewritten flow:
- taps product_card_1003, tab_cart and checkout_button by id;
- proves each step worked with an assertion rather than a blind wait: at least that the cart badge (cart_badge) shows 1 after "Add to cart", plus an assertion on the product page (product_title) or the cart screen (cart_title) before acting on it;
- checks the result with an assertion on id order_status / "Order placed", with no long extendedWaitUntil (the confirmation takes a second or two, which a plain assertion already waits for);
- still tests the same journey: open a product, add it to the cart, check out, see the order placed.
FAIL otherwise, and say which point failed.
