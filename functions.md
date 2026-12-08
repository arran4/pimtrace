# Functions

| Function Def | Description |
| --- | --- |
| `f.as[Any,String]` | Renames the column to a specific name |
| `f.count` | Returns a count of lines represented by this |
| `f.count[Any]` | Returns the number of truthy elements returned |
| `f.date[String]` | Converts time string to a date and returns a canonical date string (YYYY-MM-DD) keeping local timezone |
| `f.date[Integer]` | Converts Unix time to a date and returns a canonical date string (YYYY-MM-DD) keeping local timezone |
| `f.day[String]` | Converts time string to a date and returns the day of the month of that date |
| `f.day[Integer]` | Converts Unix time to a date and returns the day of the month of that date |
| `f.duration` | Returns the duration in integer seconds of an iCalendar event or task. |
| `f.hour[String]` | Converts time string to a date and returns the hour of the day (0-23) of that date |
| `f.hour[Integer]` | Converts Unix time to a date and returns the hour of the day (0-23) of that date |
| `f.month[String]` | Converts time string to a date and returns the month number of that date |
| `f.month[Integer]` | Converts Unix time to a date and returns the month number of that date |
| `f.sum` | Returns integer 1 |
| `f.sum[Any]` | Returns the exact integer or decimal sum of numeric values (skipping blank/null values; failing on non-numeric or non-finite inputs and integer overflow) |
| `f.weekday[String]` | Converts time string to a date and returns the weekday name (e.g. Monday) of that date |
| `f.weekday[Integer]` | Converts Unix time to a date and returns the weekday name (e.g. Monday) of that date |
| `f.year[String]` | Converts time string to a date and returns the year number of that date |
| `f.year[Integer]` | Converts Unix time to a date and returns the year number of that date |
