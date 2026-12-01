---
description: Rewrites a flaky flow the way the skill says (no sleeps, stable selectors, assert outcomes)
tags: [flows]
max_turns: 25
timeout_seconds: 600
allowed_tools: [Read, Write, Edit, Glob, Grep, Skill]
---
This tb flow is flaky in CI. Make it reliable and write the fixed version to
flows/checkout.yaml. Keep what it tests the same.

```yaml
appId: com.acme.shop
---
- launchApp:
    clearState: true
- tapOn:
    index: 3
- waitForAnimationToEnd
- tapOn: "Add to cart"
- retry:
    maxRetries: 3
    commands:
      - tapOn: "Cart"
- tapOn:
    point: "50%,92%"
- extendedWaitUntil:
    visible: "Order placed"
    timeout: 120000
```

What you know about the screens: product cards have ids product_card_<sku>, and the card `index: 3` picks
is product_card_1003; the cart tab has id tab_cart; the checkout button at the bottom of the
cart has id checkout_button; the order confirmation shows id order_status with text
"Order placed" a second or two after checkout. The product page has a title with id
product_title, and after "Add to cart" the cart tab shows a badge with id cart_badge reading
"1". The cart screen has a heading with id cart_title.
