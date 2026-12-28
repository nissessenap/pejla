# Valid in Python 3.11, but not in 3.10.


# want groups: arguments 2, complexity 6, conditional 1, length 9, nesting 3
def groups(tasks, *args: *Ts) -> tuple[*Ts]:
    try:
        run(tasks)
    except* (ValueError, TypeError) as group:
        for error in group.exceptions:
            if error or args:
                print(error)
    except* OSError:
        pass
    return table[*tasks, *(args)]
