abi <abi/4.0>,

# Allow Chromium and GTK to create their own sandboxes inside the browser container.
profile patool-browser flags=(unconfined) {
  userns,
}
