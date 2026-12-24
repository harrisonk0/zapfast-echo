# Install via stock TECHO5 Setup

This is for a 2nd-generation Echo Show 5 already running TECHO5. Never flash anything to install this add-on. There is no universal install URL: your computer builds and temporarily serves its own entry. The [quick installer](../README.md#install) handles this when your Linux computer and Echo are on the same LAN. Follow the manual hosting steps below only if you need to serve the entry yourself.

## Optional: serve your build manually

1. Build and checksum the files using the [build instructions](BUILD.md).
2. Copy the five pinned files (`addon.json`, `zapfast-echo-arm`, `runtime.tar.gz`, `focus.tar.gz`, `keyboard.tar.gz`) to the directory in your `BASE_URL`. Put `entry.json` at a stable URL you can keep using for updates. `entry.json` may live in the same directory for a one-off test. Verify the hosted bytes match the pins in the entry before opening Setup.
3. Use HTTPS for a publicly reachable host. For a temporary local test, TECHO5 permits plain HTTP on its own network; bind the test server only to your intended LAN interface and restrict access as needed. The HTTP entry and the HTTP assets must use the same allowed local staging setup. Close the temporary server when the test is complete. Do not open internet access to the Echo or publish its pairing code.

## Install and link

1. Open the Echo's stock Setup page. Under **System → Add-ons**, choose **Install your own add-on** and paste your `entry.json` URL.
2. Choose **Look at it**. Confirm it says `zapfast-echo`, lists `screen` and `panel`, requests no ports, and is not root. Review the download sizes and the warning that the add-on has not been reviewed by the TECHO5 catalog. If anything differs, stop and rebuild or check the entry.
3. Approve **Install**. Open ZapFast from the add-on's page on the Echo. Wait for the QR to appear. If needed, tap **Fit QR** in the top bar.
4. On your phone, open WhatsApp's **Linked devices** and scan the QR directly. Do not screenshot or upload the code. Linking adds a device to your WhatsApp account.
5. Try an unsent draft. Tap the composer. If the keyboard does not show automatically, tap **Keyboard**. Type `teh` then Space, hold Backspace, and hide the keyboard from its toolbar. Swipe down from the top edge to return to the TECHO5 clock.

## Update or remove

From the installed add-on row in Setup, use **Check its entry for an update**. Stage new versioned files first, verify the hosted pins, then swap your stable entry URL to the new entry. Keep prior pinned files available until Setup finishes the trial and you have tested the new version. Never reinstall and discard app data merely to apply an update. The stock updater will not treat an older version as an upgrade. See [TECHO5's Setup documentation](https://github.com/HuskerMinion/techo5/blob/main/docs/setup.md#your-own-add-ons) for its review, trial and removal behavior.

To stop using it, unlink the Echo in WhatsApp's **Linked devices** first, then remove the add-on in Setup. Keep or delete its local state deliberately; deleting it can remove local archive and linkage data. Do not post screenshots of account settings, logs with identifiers, or pairing screens that may still work.
