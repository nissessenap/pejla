# Valid in Python 3.12, but not in 3.11.

type Pair[T] = tuple[T, T]
type Handler[**P, *Ts, T: (int, str)] = dict[P, tuple[*Ts, T]]


class Box[T: Sequence[int]]:
    # want Box.put: complexity 5, conditional 1, length 4
    @override
    def put[S: int, *Ts, **P](self, item: T, *rest: S) -> f"{'a' if S else 'b'}":
        return f"{item["name"] or rest[0]!r:>{len("width") + 1}} {", ".join(
            x for x in rest  # a comment, and quotes: "'
            if x and item
        )}"

    # want Box.text: arguments 1, complexity 2, conditional 1, length 1
    def text(self, item):
        return f"{item:'>10} {item:%H:%M} \N{BULLET} {{ {item!r} }}" f"{f"{f"{item and 1}"}"}"
