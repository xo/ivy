# D93. A page of moved elements is reflow

Status: Decided. Amends D86.

D86 puts a page whose faults are all moved words, or moved words and moved
elements, in the class reflow. A page with moved elements and no moved word
stayed in the class moved.

## The decision

The maintainers decided on 2026-12-08 that a page whose only faults are
moved elements is in the class reflow too. The class moved stays for the
count of moved elements of a page.
