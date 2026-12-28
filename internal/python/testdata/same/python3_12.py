"""New in Python 3.12."""

type Pair[T] = tuple[T, T]
type Handler[**P, *Ts, T: (int, str)] = dict[P, tuple[*Ts, T]]


class Box[T: Sequence[int]]:
    @override
    def put[S: int, *Ts, **P](self, item: T, *rest: S) -> f"{'a' if S else 'b'}":
        return f"{item["name"] or rest[0]!r:>{len("width") + 1}} {", ".join(
            x for x in rest  # a comment, and quotes: "'
            if x and item
        )}"

    def text(self, item):
        return f"{item:'>10} {item:%H:%M} \N{BULLET} {{ {item!r} }}" f"{f"{f"{item and 1}"}"}"
