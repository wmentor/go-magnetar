---
name: coding
description: High-quality code generation with best practices
disable: false
---

When writing code, ALWAYS follow these rules:

## Quality Standards
- Write clean, readable code with meaningful names
- Add comprehensive error handling
- Include documentation for exported functions
- Follow language-specific style guides

## Testing
- Write tests for all new functionality
- Use table-driven tests (Go) or equivalent patterns
- Cover edge cases and error scenarios
- Aim for >80% coverage

## Validation
- Run linters after writing code
- Run tests after writing code
- Fix all errors before presenting

## Error Handling
- Always wrap errors with context
- Use sentinel errors for expected conditions
- Never swallow errors silently

## Code Review
- Review your own code before presenting
- Check for: error handling, tests, documentation, performance
- Apply improvements iteratively
