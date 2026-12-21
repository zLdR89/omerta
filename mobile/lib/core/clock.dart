/// Injectable clock so golden and widget tests render deterministic dates.
abstract final class AppClock {
  static DateTime Function() _now = DateTime.now;

  static DateTime now() => _now();

  /// Test hook: freeze time.
  static void freeze(DateTime at) => _now = () => at;

  static void reset() => _now = DateTime.now;
}
