"""schemathesis business-code contract checks.

Convention of this project: errors are always HTTP 200, and the real status is in the code field of the response body (0=success, 4xxx=business error).
The built-in schemathesis checks do not understand this convention, so this hook adds two assertions:

1. code=4600 (internal server error) counts as a failure - a parameter error must not be swallowed by the catch-all error,
   and should return 4601 (format error) / 4602 (validation error);
2. a negative (malformed) case that returns code=0 counts as a failure - malformed input must not be accepted as success.

Known false positives and how they are avoided:
- schemathesis generates negative cases that "only append unknown query/header parameters",
  and the API ignoring unknown parameters and returning code=0 is normal REST behaviour, so they are filtered out below;
- for string parameters without a declared pattern/format in swagger (such as group_id), any garbage string counts as a
  positive case and this hook cannot catch it - those have to be reflected by returning 4602 once binding validation is in place.
"""

import json

import schemathesis
from schemathesis.core import NOT_SET


def _only_unknown_extras(case) -> bool:
    """Whether the negative mutation comes only from an unknown header / an empty-name query parameter (normally ignored by the API)."""
    if case.body is not NOT_SET:
        return False
    headers = case.headers or {}
    if any(k.lower().startswith("x-schemathesis") for k in headers):
        return True
    query = case.query or {}
    declared = {p.name for p in case.operation.query}
    return all((not k) or (k not in declared) for k in query)


@schemathesis.check
def business_code_contract(ctx, response, case):
    try:
        body = json.loads(response.content)
    except Exception:
        return  # non-JSON response (swagger UI, etc.), not applicable
    code = body.get("code")

    if code == 4600:
        raise AssertionError(
            f"parameter error was swallowed into internal server error (4600), should return 4601/4602: "
            f"{case.method} {case.path}"
        )

    is_negative = getattr(
        getattr(getattr(case.meta, "generation", None), "mode", None),
        "is_negative",
        False,
    )
    if is_negative and code == 0 and not _only_unknown_extras(case):
        raise AssertionError(
            f"malformed input was accepted (code=0): {case.method} {case.path} "
            f"body={case.body!r}"
        )
