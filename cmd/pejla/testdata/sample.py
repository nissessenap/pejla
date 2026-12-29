"""Small functions with known problems. The tests in cmd/pejla check that pejla finds them."""

lazy import json


class Sample:
    def many_arguments(self, a, b, c, d, e):
        return a + b + c + d + e

    async def deep(self, a):
        if a > 1:
            for b in range(a):
                try:
                    while b:
                        b = await b
                finally:
                    print(b)


def complex(a):
    match a:
        case 1:
            return "one"
        case 2:
            return "two"
        case 3:
            return "three"
        case 4:
            return "four"
        case 5:
            return "five"
        case 6:
            return "six"
        case 7:
            return "seven"
        case 8:
            return "eight"
        case _:
            return "many"


def long_condition(a, b):
    return a > 1 and b > 1 and a != b and a != 2


# pejla:accept arguments; the callers need all of them
def accepted(a, b, c, d, *e):
    return a > b and b > c and c > d and d > e


def accepted_for_ruff(a, b, c, d, e):  # noqa: PLR0913
    return a + b + c + d + e


# Just below the limits, so nothing is found below here.


def almost_too_many_arguments(a, b, c, d):
    return json.dumps(a or b)


def almost_too_deep(a):
    if a > 1:
        while a > 2:
            for b in range(a):
                with b:
                    print(b)
