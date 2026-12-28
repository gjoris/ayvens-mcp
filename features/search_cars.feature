Feature: Search the Ayvens stock
  As someone looking for a used car
  I want to search the full Ayvens stock with its reservation status
  So that I do not travel to a car that is already reserved

  Background:
    Given the Ayvens site has the fixture stock

  Scenario: Reservations are visible, which AutoScout24 does not show
    When I call "search_cars" with:
      """
      {}
      """
    Then the call succeeds
    And the result has 4 cars
    And car "94d160e5-be-opel-astrasportstourer" has "status" "Gereserveerd"
    And car "94d160e5-be-opel-astrasportstourer" has "reserved" "true"
    And car "392768-skoda-enyaq" has "available" "true"
    And car "372633-bmw-x1" has "status" "Binnenkort beschikbaar"
    And the status count of "Gereserveerd voor Re-lease" is 1

  Scenario: A car reserved for a used-car lease customer is told apart
    When I call "search_cars" with:
      """
      {"model": "Model Y"}
      """
    Then the cars are "390240-tesla-modely"
    And car "390240-tesla-modely" has "status" "Gereserveerd voor Re-lease"
    And car "390240-tesla-modely" has "reserved_for_lease" "true"
    And car "390240-tesla-modely" has "reserved" "true"

  Scenario: Only free cars
    When I call "search_cars" with:
      """
      {"alleen_vrij": true}
      """
    Then the cars are "392768-skoda-enyaq"

  Scenario: Every car has its showroom, and I can filter on it
    When I call "search_cars" with:
      """
      {"showroom": "luik"}
      """
    Then the cars are "392768-skoda-enyaq"
    And car "392768-skoda-enyaq" has "showroom" "Luik"

  Scenario: A car in no location has no showroom
    When I call "search_cars" with:
      """
      {"merk": "bmw"}
      """
    Then the cars are "372633-bmw-x1"
    And car "372633-bmw-x1" has "showroom" ""

  Scenario Outline: Filters
    When I call "search_cars" with:
      """
      <filter>
      """
    Then the cars are "<cars>"

    Examples:
      | filter                                                       | cars                                                 |
      | {"brandstof": "elektrisch"}                                  | 392768-skoda-enyaq, 390240-tesla-modely              |
      | {"merk": "Škoda", "model": "enyaq"}                          | 392768-skoda-enyaq                                   |
      | {"zoekterm": "trekhaak"}                                     | 94d160e5-be-opel-astrasportstourer                   |
      | {"prijs_min": 20000, "prijs_max": 30000}                     | 392768-skoda-enyaq, 372633-bmw-x1                    |
      | {"km_max": 50000}                                            | 94d160e5-be-opel-astrasportstourer                   |
      | {"bouwjaar_min": 2022}                                       | 94d160e5-be-opel-astrasportstourer, 390240-tesla-modely |
      | {"inschrijving_vanaf": "2023-10", "inschrijving_tot": "2023-10"} | 94d160e5-be-opel-astrasportstourer               |
      | {"inschrijving_tot": "2021-12"}                              | 392768-skoda-enyaq, 372633-bmw-x1                    |

  Scenario Outline: Sorting and limit
    When I call "search_cars" with:
      """
      <params>
      """
    Then the cars are "<cars>"
    And the total number of matches is 4

    Examples:
      | params                          | cars                                                                                        |
      | {"sorteer": "price"}            | 94d160e5-be-opel-astrasportstourer, 372633-bmw-x1, 392768-skoda-enyaq, 390240-tesla-modely |
      | {"sorteer": "mileage"}          | 94d160e5-be-opel-astrasportstourer, 372633-bmw-x1, 390240-tesla-modely, 392768-skoda-enyaq |
      | {"sorteer": "year"}             | 94d160e5-be-opel-astrasportstourer, 390240-tesla-modely, 372633-bmw-x1, 392768-skoda-enyaq |
      | {"sorteer": "price", "limit": 2} | 94d160e5-be-opel-astrasportstourer, 372633-bmw-x1                                         |

  Scenario: Grid values are in Dutch
    When I call "search_cars" with:
      """
      {"merk": "opel"}
      """
    Then car "94d160e5-be-opel-astrasportstourer" has "gearbox" "Automaat"
    And car "94d160e5-be-opel-astrasportstourer" has "body" "Stationwagen"
    And car "94d160e5-be-opel-astrasportstourer" has "color" "Zwart"

  Scenario: The stock is cached
    When I call "search_cars" with:
      """
      {}
      """
    And I call "search_cars" with:
      """
      {"alleen_vrij": true}
      """
    Then the site received 1 request for the full stock
