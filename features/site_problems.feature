Feature: Problems on the Ayvens site
  As a user of the MCP server
  I want a clear error when the site fails or changes
  So that I never get an empty or partial result that looks valid

  Background:
    Given the Ayvens site has the fixture stock

  Scenario: The site is down
    Given the site answers the stock with HTTP 503
    When I call "search_cars" with:
      """
      {}
      """
    Then the call fails with "HTTP 503"

  Scenario: The site is down while I look up a car by id
    Given the site answers the stock with HTTP 503
    When I call "get_car" with:
      """
      {"car": "390240"}
      """
    Then the call fails with "HTTP 503"

  Scenario: The site cannot say where cars are
    Given the site answers the stock per location with HTTP 500
    When I call "search_cars" with:
      """
      {}
      """
    Then the call fails with "HTTP 500"

  Scenario: The car was sold
    Given the site answers detail pages with HTTP 404
    When I call "get_car" with:
      """
      {"car": "390240"}
      """
    Then the call fails with "no longer available on Ayvens"

  Scenario: The site changed its tiles
    Given the site no longer marks the link of a tile
    When I call "search_cars" with:
      """
      {}
      """
    Then the call fails with "page structure changed"

  Scenario: The site lists no cars at all
    Given the site lists no cars
    When I call "search_cars" with:
      """
      {}
      """
    Then the call fails with "the first grid page returned no cars"
