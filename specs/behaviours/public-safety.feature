Feature: Public output is screened before it leaves the repository

  The public-safety gate is the program in scripts/public-safety/, with its logic in
  scripts/lib/publicsafety/. One step registry, tests/bdd/publicsafety, binds every
  scenario three times: in memory at unit level, over real Git repositories with a stub
  scanner at integration level, and against the built program end to end.

  Background:
    Given a repository that publishes its commits, branch names, and pull requests
    And the public-safety gate is declared first on the pre-push and pull-request surfaces

  Rule: A scan that cannot be trusted is not a scan that passed

    Scenario: The pinned scanner is the only scanner
      Given the approved digest table
      When the wrapper reports its pin
      Then it names TruffleHog 3.97.1 and this platform's approved digest
      And a platform outside the supported matrix is refused
      And a cached scanner that no longer matches what was extracted is refused

    Scenario: A scanner cache never exposes a scanner without its stamp
      Given a first-time run has extracted the pinned scanner but not yet stamped it
      When a second first-time run completes against the same scanner cache
      Then no scanner appears at the cache path without its stamp
      And both runs exit 0 and the cache holds exactly one published scanner
      And a run that loses the publish race keeps the winner's entry exactly as published
      And a run killed between extraction and stamping leaves no scanner at the cache path
      And a scanner with no stamp at the cache path is refused with exit 2

    Scenario: A malformed shape set makes publication ineligible
      Given a shape set that is absent, unreadable, empty, or malformed
      When the wrapper runs
      Then it exits 2 and names what could not be trusted
      And it never prints a line of the shape set

    Scenario: A shape set carrying a literal private term is malformed
      Given a shape set row whose kind is not a regular expression
      When the wrapper runs
      Then it exits 2
      And the reason is that a public repository's shape set states shapes only

    Scenario: A scanner error blocks
      Given a scanner that fails or emits a record shape nobody declared
      When the wrapper runs
      Then it exits 2
      And no scanner stream reaches the output

  Rule: Detection and non-disclosure are proved before real material is read

    Scenario: A synthetic canary proves the scanner detects
      Given an inert, unissued token-shaped marker assembled at runtime outside the repository
      When the wrapper runs its canary
      Then the scanner reports a finding
      And the canary value appears in no stream and in no retained file
      And the canary directory is removed
      And a canary that detects nothing blocks the repository scan
      And no private key is created or read

    Scenario: Canary fails closed
      Given a canary scan with missing detection, disclosure, or scanner failure
      When the wrapper runs its canary
      Then it exits 2 before scanning outbound material
      And sanitized output contains none of the inert marker
      And temporary canary data is removed, including when the wrapper is interrupted

  Rule: A finding says enough to act on and nothing more

    Scenario: A blocked run does not reproduce what blocked it
      Given outbound content carrying a credential
      When the wrapper runs
      Then it exits 1
      And each diagnostic carries a detector, a screened path, a line, and a status
      And the credential value, the raw JSON, and every scanner stream are absent

    Scenario: A generic private shape blocks
      Given outbound content carrying an absolute maintainer home path, Unix or Windows, or a private address
      When the wrapper runs
      Then it exits 1 for the shape class that matched

    Scenario: Clean content passes
      Given outbound content carrying nothing prohibited
      When the wrapper runs
      Then it exits 0 and says which surface was screened

  Rule: Every publication surface is named

    Scenario: The surface set is closed
      Given each declared surface in turn
      When the wrapper runs with clean content
      Then it exits 0
      And a surface outside the set is a scan error rather than a default

  Rule: A surface that cannot be listed or read is not clean

    Scenario: A listing failure blocks
      Given a surface that derives its inputs from Git, and a Git that cannot list them
      When the wrapper runs
      Then it exits 2 and reports the surface as blocked rather than clean

    Scenario: An unreadable listed file blocks
      Given a surface that derives its inputs from Git, and a listed file that cannot be read
      When the wrapper runs
      Then it exits 2 and reports the surface as blocked rather than clean
      And it prints nothing of the file's content

    Scenario: A listed name Git would quote is still screened
      Given a derived surface listing a non-ASCII file name, and that file carries a private shape
      When the wrapper runs
      Then it exits 1 and names the file and the line

  Rule: Everything a surface would publish is screened

    Scenario: Content that is not clean text is screened by shape
      Given outbound content whose private shape shares a file with a NUL byte or an invalid UTF-8 sequence
      When the wrapper runs
      Then it exits 1 and names the file and the line
      And no finding reproduces what matched

    Scenario: A type change is screened
      Given a committed symbolic link, and a staged regular file in its place that carries a private shape
      When the staged change and then the range that commits it are screened
      Then both screens exit 1 and name the file and the line

    Scenario: A staged value is screened although the working tree dropped it
      Given staged files carrying a private shape that the working tree has since edited out or deleted
      When the wrapper runs
      Then it exits 1 and names the file and the line
      And a value that only the working tree holds is not screened as staged

  Rule: History is outbound, not only the final tree

    Scenario: A pushed range is screened commit by commit
      Given a range one of whose commits adds a maintainer home path that a later commit deletes
      When the range is screened at pre-push or on a pull request
      Then it exits 1 and names the commit, the file, and the line
      And each commit message in the range is screened
      And content the range did not add is not screened again
      And a merge contributes only what it resolved beyond the automatic merge
      And a range missing its base or its head is a scan error
