"""New in Python 3.13."""

type Pair[T = int, *Ts = *tuple[int, ...], **P = [int, str]] = dict[T, tuple[*Ts]]


class Box[T: (int, str) = int, S = dict[str, list[int]]]:
    def put[R = T, *Ts = *tuple[int, str]](self, item: R = 1, other: S = {}) -> T:
        if item or other:
            return item


async def after[
    T: int = (
        bool
    ),
](a: T): return a
