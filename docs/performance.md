# What keeps parity fast

[Back to the README](../README.md#performance)

- **Unchanged text reused.** Swapping names copies a file only when a swap matches, and otherwise hands back the input unchanged.
- **Bytes that start no name passed over.** Swapping names tries a swap only where a name could start.
- **Globs matched in place.** A glob and a path are walked segment by segment without splitting either, and a segment with no special character is compared directly.
- **Each path checked once against ignore rules.** The walk enters only folders it keeps, so it never checks a file's folders again for each file.
- **Each line hashed once.** The line diff finds the lines unique to a region with one map, not one for counts and one for positions.
