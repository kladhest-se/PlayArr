# Add to PlayArr for macOS Safari

Unzip the app, move it to Applications, open it and enable Add to PlayArr in Safari Settings → Extensions. Open a supported page and use the extension toolbar button. Enter your PlayArr web address, choose the library and click Open for review. The popup remembers the address in local extension storage. It sends a page link and library choice, with no cookies or API keys.

Build with Xcode 27 and Node using ./build.sh. Set PLAYARR_SIGN_IDENTITY if you have multiple Developer ID Application certificates. The script signs both targets with the hardened runtime, packages the app, verifies the archive and tests link handling using a simulated browser API. It does not submit anything for notarization.
