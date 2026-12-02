/* PCPLOT: TABLE and PLOT, an expression's values in columns and as a
   graph (fcalc's module FCPLOT). Each takes the line the command came
   from, whose text its headings and legend quote. */

DECLARE
    TABLE_COMMAND ENTRY(CHARACTER(*) VARYING),
    PLOT_COMMAND ENTRY(CHARACTER(*) VARYING);
