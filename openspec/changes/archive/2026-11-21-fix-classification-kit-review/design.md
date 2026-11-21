## Publication

Prepare and verify components in a staging subdirectory on the same filesystem. When updating an existing directory, keep unrelated files
in place and back up each component scheduled for replacement. Install
the manifest last. If publication fails, attempt to restore the old
components. The previous kit is loadable after a successful rollback. If
restoration fails, return both errors and the backup directory path.
`Load` and publication are serialized within one process. `LoadFS` uses
its caller's snapshot or synchronization and invokes filesystem methods
without a package lock. A caller-provided filesystem can publish a kit
from a read callback. Separate processes sharing a mutable directory
must coordinate the entire operations or use immutable version paths.
An external lock coordinates access while the processes are running. It
does not restore files if a process stops midway through publication.

## Kit configuration

Combine all rule sets in order into the format's single rule file.
Reject invalid data before publishing or returning a loaded kit.
Check profile-name collisions before invoking a shared analyzer. Compare
effective filters as sets and ignore empty or unused filters.

## Merge

Keep the priority policy. Index accepted ranges to avoid comparing
disjoint spans. Hash byte-length-prefixed strings and count-prefixed lists
with merge version 3. Preserve invalid UTF-8 because type matching uses
exact strings. The extractor version stays unchanged because
the existing extraction entry point is unchanged. Re-extract stored
merged results from builds that used the earlier merge version.
