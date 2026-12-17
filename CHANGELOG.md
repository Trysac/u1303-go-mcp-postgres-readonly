# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project
adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- Added: read-only MCP server for PostgreSQL exposing list_schemas, list_tables, describe_table and query over MCP stdio, with a schema allowlist, SELECT-only policy with a pure-function allowlist, READ ONLY transactions with statement timeout and row cap, and a JSON audit log.
- Initial project structure from the factory utility template.
