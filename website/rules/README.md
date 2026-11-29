# Sanitization rules

The rules contain the patterns/specific fields and the approach to sanitize them.

## Rule file
Each rule file is in the yaml format stored as `website/rules/<file_extension>.yaml`.<br>
For example, the rule file for HARs will be `website/rules/har.yaml`.<br>
The command line tool can also load additional rule files, which are merged with these (see [doc/USAGE.md](../../doc/USAGE.md#custom-rules)).<br>
Each file can have one or more rules.

### File format
The format is as follows:
```
description: <Description of the file format and some info on the kind of info sanitized.>
format: <json>
rules:
    <json_path_pattern>:
        description: <Information on what this rule sanitizes>
        action: <contextual_replacement|remove>
    ...
```
For an actual rule file, refer to [har.yaml](har.yaml)

### Rule format
As shown in the file format example above, a rule format looks like this:
```
<json_path_pattern>:
    description: <Information on what this rule sanitizes>
    action: <contextual_replacement|remove>
```
The `rules` section can contain one or more of these.
The `action` for each rule can be one of the following:
 - `contextual_replacement` - Identical values are replaced with the same replacement value for context preservation. For example, there may be multiple rules sanitizing multiple fields with the sensitive value `topsecret`, and in this action it replaces all occurrences of `topsecret` with the same value.<br>
   The replacement is deterministic: it is `<SecretPrefix>_<SHA-256 hash of the value>` (Eg: `secret_5a4f...`), so the same value always maps to the same replacement, across files and runs.
 - `remove` - Replaces the sensitive value with `<REMOVED>`.

`SecretPrefix` and the `<REMOVED>` text can be changed in [`script/config.json`](../script/config.json).<br>
Values that are already sanitized (i.e. the whole value is `<SecretPrefix>_<hash>` or `<REMOVED>`) are left unchanged, so a file can be safely sanitized more than once. Values that only contain a replacement (Eg: a cookie header with one sanitized cookie) are still sanitized.<br>
Rules should match string values. Matched values that aren't strings (Eg: numbers or objects) are skipped and reported as errors.

### JSON path notes
Rules are [JSONPath](https://github.com/PaesslerAG/jsonpath) expressions. Filters can use all the [gval](https://github.com/PaesslerAG/gval) operators, including:
- `==` - Exact, case sensitive match (Eg: `@["name"] == "Cookie"` does not match a header named `cookie`).
- `=~` - Regular expression match. Use `(?i)` to match case-insensitively, and `^...$` to match the whole name (Eg: `@["name"] =~ "(?i)^(cookie|set-cookie)$"`). Header names should be matched case-insensitively, as they're lowercase in HTTP/2 requests.
- `||`, `&&` - Combine conditions (Eg: `@["name"] == "a" || @["name"] == "b"`).

Writing the keys in single quotes avoids escaping the double quotes in them:
```
rules:
  '$["log"]["entries"]..["headers"][?(@["name"] =~ "(?i)^x-api-key$")]["value"]':
    description: Contextually replace the X-API-Key header value.
    action: contextual_replacement
```

Other notes:
- Don't use the recursive search operator (`..`) to match at a depth greater than 2, as it breaks the conversion to the JSON key notation.
- Rules can overlap. If a value is matched by both a `remove` and a `contextual_replacement` rule, it's removed (Eg: [har.yaml](har.yaml) removes the `OTZ` cookie, and contextually replaces all other cookies).
- Rules replace whole values. Secrets inside larger values, such as tokens in a URL (`request.url`) or a request or response body (`postData.text`, `content.text`), aren't sanitized.
