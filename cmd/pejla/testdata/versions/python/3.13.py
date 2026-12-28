# Valid in Python 3.13, but not in 3.12.

type Pair[T = int, *Ts = *tuple[int, ...], **P = [int, str]] = dict[T, tuple[*Ts]]


class Box[T: (int, str) = int, S = dict[str, list[int]]]:
    # want Box.put: arguments 2, complexity 3, conditional 1, length 2, nesting 1
    def put[R = T, *Ts = *tuple[int, str]](self, item: R = 1, other: S = {}) -> T:
        if item or other:
            return item


# want after: arguments 1, complexity 1, length 1
async def after[
    T: int = (
        bool
    ),
](a: T): return a
