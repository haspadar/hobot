# Exclude the internal omnibox UI from diagnostic child targets

Chromium can attach its own omnibox UI while diagnostics read a static page. Treating that browser-owned target as page-created incorrectly stops the case with child_target_blocked.

Exclude only targets whose type is browser_ui and whose URL is exactly chrome://omnibox-popup.top-chrome/omnibox_popup_aim.html. Preserve the existing pause-and-close guard for every other new target, including page targets, popups, workers and unknown types. Do not resume the excluded UI target or change the auto-attach policy.
