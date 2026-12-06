# ADR-016: Colors come from the theme alone

## Status

Accepted

## Context

File managers often color names by `LS_COLORS`. That makes the screen depend on the environment: the same directory looks different from one shell to another, and the golden tests, which compare the colors of every cell, would change with the machine that runs them. Colors written where they are used also drift apart, and a light terminal gets colors chosen for a dark one.

## Decision

- Every color comes from [internal/theme](../../internal/theme). File names are colored by the theme too; `LS_COLORS` is not read.
- A theme defines every color the screen uses, and a dark and a light theme are both kept; the user picks one for each background.
- The golden tests draw with each theme and on a light background.

[theme_test.go](../../internal/theme/theme_test.go) checks that every theme is complete.

## Alternatives

- Following `LS_COLORS`. The colors would depend on the environment, the goldens with them, and the theme would no longer decide them.

## Consequences

- A user who has tuned `LS_COLORS` does not see it in tfx.
- A new color is added to every theme, not written where it is used.
