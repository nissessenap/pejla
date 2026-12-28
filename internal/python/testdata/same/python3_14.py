"""New in Python 3.14."""


def read(name: Later):
    try:
        return t"{name!r:>{width}} {'a' or name}" + rt'\d{name}'
    except ValueError, TypeError:
        return None
    except OSError:
        return None
    finally:
        print(name)


class Later: ...
