"""New in Python 3.11."""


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
