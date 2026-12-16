## ADDED Requirements

### Requirement: Direct script JSON selection
The system SHALL select strict JSON from a configured script and JSON pointer, preserve numeric tokens and object/array shape, and reject malformed input before storage.

#### Scenario: Model selection
- **WHEN** a script contains valid JSON with a model object
- **THEN** only the selected object is returned with its numeric types preserved

#### Scenario: Malformed script
- **WHEN** script JSON is malformed
- **THEN** selection fails without replacing stored data
