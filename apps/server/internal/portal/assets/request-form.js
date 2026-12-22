// The request form's times, in the visitor's own time zone.
//
// A page that lists waking times reads the form in the zone it lists them in.
// A page without any has no zone to go by, and falls back to UTC, which it
// says. Where a script can run, the browser knows the visitor's zone, so the
// form is read in that instead and says so. Nothing is sent but the zone the
// chosen times are in.
(function () {
  "use strict";
  var field = document.querySelector('input[name="zone_id"][data-own-zone]');
  var label = document.getElementById("form-zone");
  if (!field || !label || !window.Intl) return;
  var zone = "";
  try {
    zone = Intl.DateTimeFormat().resolvedOptions().timeZone || "";
  } catch (error) {
    return;
  }
  if (!zone) return;
  field.value = zone;
  label.textContent = "Times are in your own time zone, " + zone.replace(/_/g, " ") + ".";

  // The earliest time offered was written in UTC; it is now, on this clock.
  function two(value) {
    return (value < 10 ? "0" : "") + value;
  }
  var now = new Date();
  var earliest =
    now.getFullYear() + "-" + two(now.getMonth() + 1) + "-" + two(now.getDate()) +
    "T" + two(now.getHours()) + ":" + two(now.getMinutes());
  var inputs = document.querySelectorAll('input[type="datetime-local"]');
  for (var i = 0; i < inputs.length; i++) inputs[i].min = earliest;
})();
