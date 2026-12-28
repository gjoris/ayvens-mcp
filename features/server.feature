Feature: MCP server
  As an MCP client
  I want the Ayvens server to start over stdio and describe its tools
  So that an assistant can search the Ayvens stock

  Scenario: The server lists its tools
    When I list the tools
    Then the tools are "get_car, search_cars"
    And the server reports name "ayvens" and version "dev"
