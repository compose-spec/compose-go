# Contributing

Contributions should be made via pull requests. Pull requests will be reviewed
by one or more maintainers and merged when acceptable.

The goal of the Compose Go library is to facilitate parsing and loading Compose
files.

## AI-assisted contributions

compose-go follows the shared [Moby/Docker AI usage policy](https://github.com/moby/.github/blob/main/AI_POLICY.md),
synced into [AI_POLICY.md](AI_POLICY.md) by an automated workflow. That file is
a floor, not a ceiling - this section is where compose-go tightens it.

**Required for all AI-assisted PRs**:
- **Disclose** the AI tool used (GitHub Copilot, Claude Code, ChatGPT, Cursor, etc.)
- **Link to an approved issue** - only submit PRs for issues labeled `status/approved`;
  drive-by PRs that don't reference one will be closed
- **Test thoroughly** - run `make test` and `make lint`, and show the
  problem is real: a compose file that reproduces it, or a test that fails
  without your change
- **Follow existing patterns** - read [AGENTS.md](AGENTS.md) and [TESTING.md](TESTING.md),
  and match nearby code
- **Understand your code** - you must be able to explain every line
- **Remove `AI_AGENT_DISCLOSURE.md` before opening the PR** - some agents create
  this file as a checkpoint marking work that hasn't been independently reviewed
  yet; review the change yourself, then delete it. An automated check blocks
  merge while it's present
- **Stick around** - a merge isn't the finish line; follow up on review comments
  and fix regressions afterwards

**PRs that don't follow these rules will be closed.** Contributors who repeatedly
ignore this policy may be banned from the repository.

If you're still learning, we encourage writing the code yourself rather than
relying on AI - you'll get better feedback that way. See
[AI_POLICY.md](AI_POLICY.md) for the full shared policy, including why this
isn't an anti-AI stance.

## No contribution farming

Contribution farming is forbidden - see [No contribution farming](AI_POLICY.md#no-contribution-farming)
in AI_POLICY.md for what that covers and why. This applies regardless of
whether AI was involved.

## Commit Messages

Commit messages should follow best practices and explain the context of the
problem and how it was solved– including any caveats or follow up changes
required. They should tell the story of the change and provide readers an
understanding of what led to it.

[How to Write a Git Commit Message](http://chris.beams.io/posts/git-commit/)
provides a good guide for how to do so.

In practice, the best approach to maintaining a nice commit message is to
leverage a `git add -p` and `git commit --amend` to formulate a solid
change set. This allows one to piece together a change, as information becomes
available.

If you squash a series of commits, don't just submit that. Re-write the commit
message, as if the series of commits was a single stroke of brilliance.

That said, there is no requirement to have a single commit for a pull request,
as long as each commit tells the story. For example, if there is a feature that
requires a package, it might make sense to have the package in a separate commit
then have a subsequent commit that uses it.

Remember, you're telling part of the story with the commit message. Don't make
your chapter weird.

## Sign your work

The sign-off is a simple line at the end of the explanation for the patch. Your
signature certifies that you wrote the patch or otherwise have the right to pass
it on as an open-source patch. The rules are pretty simple: if you can certify
the below (from [developercertificate.org](http://developercertificate.org/)):

```
Developer Certificate of Origin
Version 1.1

Copyright (C) 2004, 2006 The Linux Foundation and its contributors.
660 York Street, Suite 102,
San Francisco, CA 94110 USA

Everyone is permitted to copy and distribute verbatim copies of this
license document, but changing it is not allowed.

Developer's Certificate of Origin 1.1

By making a contribution to this project, I certify that:

(a) The contribution was created in whole or in part by me and I
    have the right to submit it under the open source license
    indicated in the file; or

(b) The contribution is based upon previous work that, to the best
    of my knowledge, is covered under an appropriate open source
    license and I have the right under that license to submit that
    work with modifications, whether created in whole or in part
    by me, under the same open source license (unless I am
    permitted to submit under a different license), as indicated
    in the file; or

(c) The contribution was provided directly to me by some other
    person who certified (a), (b) or (c) and I have not modified
    it.

(d) I understand and agree that this project and the contribution
    are public and that a record of the contribution (including all
    personal information I submit with it, including my sign-off) is
    maintained indefinitely and may be redistributed consistent with
    this project or the open source license(s) involved.
```

Then you just add a line to every git commit message:

    Signed-off-by: Joe Smith <joe.smith@email.com>

Use your real name (sorry, no pseudonyms or anonymous contributions.)

If you set your `user.name` and `user.email` git configs, you can sign your
commit automatically with `git commit -s`.

