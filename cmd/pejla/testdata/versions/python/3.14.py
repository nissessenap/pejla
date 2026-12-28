# Valid in Python 3.14, but not in 3.13.


# want read: arguments 1, complexity 4, conditional 1, length 8, nesting 1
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
