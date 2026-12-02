/* PCPLATFORM: what differs from one system to another (fcalc's module
   FCPLATFORM): the foreign command's text, HELP, and whether a READ ends
   a prompt's line. */
DECLARE
    FOREIGN_TEXT ENTRY(CHARACTER(*) VARYING),
    SHOW_HELP ENTRY(CHARACTER(*) VARYING, ENTRY) RETURNS(BIT(1) ALIGNED),
    PROMPT_ENDS ENTRY RETURNS(BIT(1) ALIGNED);
