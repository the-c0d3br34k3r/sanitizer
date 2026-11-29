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
- Filters match exactly and are case sensitive (Eg: `@["name"] == "Cookie"` does not match a header named `cookie`).
- Don't use the recursive search operator (`..`) to match at a depth greater than 2, as it breaks the conversion to the JSON key notation.
