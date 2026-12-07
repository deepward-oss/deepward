# Spec Delta

## ADDED Requirements

### Requirement: Guard advice from analyzers
An analyzer MAY give advice for its findings: a short list of ways a human can resolve a finding, in Markdown. The `fix` pipeline SHALL put that advice into decision requests without analyzer-specific code, and SHALL fall back to a generic text when the analyzer gives none or its call fails. A failing advice call SHALL be contained like any plugin call.

#### Scenario: Analyzer with advice
- **WHEN** a guard analyzer returns two pieces of advice for a finding that rejected a change
- **THEN** the decision request lists both under the quoted finding

#### Scenario: Advice call fails
- **WHEN** the analyzer's advice call panics
- **THEN** the run records a warning with the plugin ID and the decision request uses the generic text

### Requirement: Optional hosting platform capabilities
A hosting platform plugin SHALL create a change request as a draft when asked and report whether the created request is a draft, SHALL switch a request between draft and ready, and SHALL report a merged request as `merged`, apart from `closed`. It MAY look up closed requests by source branch; without that ability the pipeline SHALL work with reduced function and say so.

#### Scenario: Platform that ignores drafts
- **WHEN** a third-party platform plugin creates a request asked to be a draft and reports it as not a draft
- **THEN** the pipeline treats it as a regular request with the decision marker and labels

#### Scenario: Merged state
- **WHEN** a platform plugin lists a pull request that was merged
- **THEN** its state is `merged`, not `closed`

#### Scenario: No closed lookup
- **WHEN** a platform plugin does not offer the closed request lookup
- **THEN** `deepward fix --publish` still publishes decision requests and warns that dismissals are not detected
