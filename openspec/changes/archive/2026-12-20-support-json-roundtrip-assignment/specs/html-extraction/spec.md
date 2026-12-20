## ADDED Requirements

### Requirement: Explicit JSON roundtrip carrier
json_assignment SHALL accept wrapper json_parse_stringify only by explicit opt-in. It SHALL read exactly JSON.parse(JSON.stringify(strict JSON)), allowing ASCII whitespace between tokens, without executing JavaScript. Extra arguments, comments within the wrapper, alternate calls, trailing expressions and repeated assignments SHALL fail. The option SHALL reject other types and unknown values. Default strict JSON behavior and shared bounds SHALL remain unchanged.

#### Scenario: Explicit roundtrip
- **WHEN** a caller explicitly selects the wrapper for context.locationData = JSON.parse(JSON.stringify({"id":1}));
- **THEN** the result is {"id":1} in offline and fetched extraction without execution

#### Scenario: Strict default and ambiguity
- **WHEN** the wrapper option is absent or two assignments occur
- **THEN** the wrapped carrier fails rather than silently accepting state

### Requirement: Explicit let carrier
json_assignment SHALL accept declaration let for a simple identifier only, requiring one strict JSON declarator and a semicolon. Independent code after the semicolon SHALL remain inert; repeated or malformed assignments SHALL fail. Default behavior SHALL remain unchanged.

#### Scenario: Explicit let
- **WHEN** declaration let selects let photos = [{"pfile":"a"}]; run();
- **THEN** the array is returned without executing run
