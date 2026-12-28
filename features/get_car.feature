Feature: Details of one car
  As someone comparing cars
  I want the full detail page of a car
  So that I know its equipment, battery and history before I visit

  Background:
    Given the Ayvens site has the fixture stock

  Scenario Outline: A car can be looked up by id, short id or URL
    When I call "get_car" with:
      """
      {"car": "<ref>"}
      """
    Then the call succeeds
    And the field "id" is "390240-tesla-modely"

    Examples:
      | ref                                                                 |
      | 390240-tesla-modely                                                 |
      | 390240                                                              |
      | https://usedcars.ayvens.com/nl-be/tesla-model-y/390240-tesla-modely.html |
      | /nl-be/tesla-model-y/390240-tesla-modely.html                       |

  Scenario: Details combine the detail page with the grid
    When I call "get_car" with:
      """
      {"car": "390240"}
      """
    Then the field "showroom" is "Aartselaar"
    And the field "status" is "Gereserveerd voor Re-lease"
    And the field "battery_kwh" is "75 kWh"
    And the field "warranty" is "Garantie van 12 maanden"
    And the field "make" is "Tesla"
    And the field "model" is "Model Y"
    And the field "price_eur" is "37990"

  Scenario: Equipment flags and data warnings
    When I call "get_car" with:
      """
      {"car": "https://usedcars.ayvens.com/nl-be/kia-ev3/389790-kia-ev3.html"}
      """
    Then the field "heat_pump" is "true"
    And the field "tow_hitch" is "true"
    And the field "camera_360" is "null"
    And the field "status" is "Gereserveerd"
    And the field "battery_kwh_title" is "81 kWh"
    And the field "data_warnings" contains "01/01/1900"

  Scenario: Details are cached
    When I call "get_car" with:
      """
      {"car": "390240"}
      """
    And I call "get_car" with:
      """
      {"car": "390240"}
      """
    Then the site received 1 request for "/nl-be/"

  Scenario Outline: Wrong references give a clear error
    When I call "get_car" with:
      """
      {"car": "<ref>"}
      """
    Then the call fails with "<error>"

    Examples:
      | ref                                        | error                                    |
      | 999999                                     | not in the current Ayvens inventory      |
      | https://example.com/nl-be/x.html           | only usedcars.ayvens.com URLs            |
      | https://usedcars.ayvens.com/nl-be/x.html   | no longer available on Ayvens            |
      | /nl-be/empty/x.html                        | no vehicle found on page                 |
